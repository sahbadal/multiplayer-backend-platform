using System;
using System.Collections.Concurrent;
using System.IO;
using System.Net.WebSockets;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.Networking;

namespace MultiplayerBackend
{
    /// <summary>
    /// Minimal client for multiplayer-backend-platform: log in over HTTP, then keep
    /// one WebSocket open for presence, parties, chat and matchmaking.
    /// Every event is raised on Unity's main thread.
    /// </summary>
    public class BackendClient : MonoBehaviour
    {
        [Header("Backend")]
        public string identityUrl = "http://localhost:8080";
        public string socialWsUrl = "ws://localhost:8082/ws";

        [Tooltip("Seconds between pings. Keep below WS_PRESENCE_TTL (90 s).")]
        public float pingInterval = 30f;

        public string AccessToken { get; private set; }
        public bool IsConnected => socket != null && socket.State == WebSocketState.Open;

        /// <summary>Every server event: (type, payload).</summary>
        public event Action<string, JToken> OnEvent;
        public event Action<MatchFound> OnMatchFound;
        /// <summary>Raised with the match id when the game server ends the match.</summary>
        public event Action<string> OnMatchEnded;
        public event Action<string> OnError;
        public event Action OnDisconnected;

        ClientWebSocket socket;
        CancellationTokenSource cts;
        readonly SemaphoreSlim sendLock = new SemaphoreSlim(1, 1);
        readonly ConcurrentQueue<Action> mainThread = new ConcurrentQueue<Action>();
        float nextPing;

        // ---------- login ----------

        /// <summary>
        /// Logs in with Meta Quest. On a headset, pass the user id and nonce from the
        /// Meta Platform SDK. The default nonce only works when the backend runs with DEV_MODE=true.
        /// </summary>
        public async Task LoginMetaQuest(string questUserId, string nonce = "mock_development_nonce")
        {
            var body = JsonConvert.SerializeObject(new { user_id = questUserId, nonce });

            using (var req = new UnityWebRequest(identityUrl + "/api/v1/auth/oauth/meta/quest", "POST"))
            {
                req.uploadHandler = new UploadHandlerRaw(Encoding.UTF8.GetBytes(body));
                req.downloadHandler = new DownloadHandlerBuffer();
                req.SetRequestHeader("Content-Type", "application/json");

                var op = req.SendWebRequest();
                while (!op.isDone) await Task.Yield();

                JObject json;
                try { json = JObject.Parse(req.downloadHandler.text); }
                catch { json = new JObject(); }

                var token = (string)json.SelectToken("data.access_token");
                if (req.result != UnityWebRequest.Result.Success || string.IsNullOrEmpty(token))
                {
                    var reason = (string)json["message"] ?? req.error;
                    throw new Exception($"Login failed ({req.responseCode}): {reason}");
                }

                AccessToken = token;
            }
        }

        // ---------- connection ----------

        public async Task Connect()
        {
            if (string.IsNullOrEmpty(AccessToken))
                throw new InvalidOperationException("Log in before connecting");

            cts = new CancellationTokenSource();
            socket = new ClientWebSocket();
            socket.Options.SetRequestHeader("Authorization", "Bearer " + AccessToken);

            await socket.ConnectAsync(new Uri(socialWsUrl), cts.Token);
            nextPing = Time.unscaledTime + pingInterval;
            _ = ReceiveLoop(socket, cts.Token);
        }

        public async Task Disconnect()
        {
            if (IsConnected)
            {
                try { await socket.CloseAsync(WebSocketCloseStatus.NormalClosure, "bye", CancellationToken.None); }
                catch (Exception) { /* already closing */ }
            }
            cts?.Cancel();
        }

        // ---------- sending ----------

        public async Task Send(string type, object payload = null)
        {
            if (!IsConnected) return;

            var bytes = Encoding.UTF8.GetBytes(JsonConvert.SerializeObject(new { type, payload }));
            await sendLock.WaitAsync();
            try
            {
                await socket.SendAsync(new ArraySegment<byte>(bytes), WebSocketMessageType.Text, true, cts.Token);
            }
            finally
            {
                sendLock.Release();
            }
        }

        public Task JoinQueue(string mode = "casual", string region = "local") =>
            Send("match.queue_join", new { mode, region });

        public Task LeaveQueue(string mode = "casual", string region = "local") =>
            Send("match.queue_leave", new { mode, region });

        public Task InviteToParty(string userId) => Send("party.invite", new { toUserId = userId });
        public Task JoinParty(string partyId) => Send("party.join", new { partyId });
        public Task LeaveParty(string partyId) => Send("party.leave", new { partyId });
        public Task SendPartyChat(string message) => Send("chat.party", new { message });
        public Task SendFriendRequest(string userId) => Send("friend.request", new { toUserId = userId });

        // ---------- receiving ----------

        async Task ReceiveLoop(ClientWebSocket ws, CancellationToken ct)
        {
            var buffer = new byte[16 * 1024];
            using (var message = new MemoryStream())
            {
                try
                {
                    while (ws.State == WebSocketState.Open && !ct.IsCancellationRequested)
                    {
                        var result = await ws.ReceiveAsync(new ArraySegment<byte>(buffer), ct).ConfigureAwait(false);
                        if (result.MessageType == WebSocketMessageType.Close) break;

                        message.Write(buffer, 0, result.Count);
                        if (!result.EndOfMessage) continue;

                        var text = Encoding.UTF8.GetString(message.GetBuffer(), 0, (int)message.Length);
                        message.SetLength(0);
                        mainThread.Enqueue(() => Dispatch(text));
                    }
                }
                catch (OperationCanceledException) { }
                catch (Exception e)
                {
                    var reason = e.Message;
                    mainThread.Enqueue(() => OnError?.Invoke(reason));
                }
            }
            mainThread.Enqueue(() => OnDisconnected?.Invoke());
        }

        void Dispatch(string text)
        {
            JObject msg;
            try { msg = JObject.Parse(text); }
            catch { return; }

            var type = (string)msg["type"];
            var payload = msg["payload"];
            OnEvent?.Invoke(type, payload);

            switch (type)
            {
                case "match.found":
                    OnMatchFound?.Invoke(payload.ToObject<MatchFound>());
                    break;
                case "match.ended":
                    OnMatchEnded?.Invoke((string)payload?["matchId"]);
                    break;
                case "error":
                    OnError?.Invoke((string)payload?["message"]);
                    break;
            }
        }

        // ---------- Unity ----------

        void Update()
        {
            while (mainThread.TryDequeue(out var action)) action();

            if (IsConnected && Time.unscaledTime >= nextPing)
            {
                nextPing = Time.unscaledTime + pingInterval;
                _ = Send("ping");
            }
        }

        void OnDestroy()
        {
            cts?.Cancel();
            socket?.Dispose();
        }
    }

    /// <summary>Payload of match.found. Each player gets only their own joinTicket.</summary>
    [Serializable]
    public class MatchFound
    {
        public string matchId;
        public string serverAddr;
        public string joinTicket;
        public string[] players;
        public string mode;
        public string region;
    }
}