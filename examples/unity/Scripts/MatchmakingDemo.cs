using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using UnityEngine;

namespace MultiplayerBackend
{
    /// <summary>
    /// On-screen buttons to log in, connect and queue, with a live event log.
    /// Add it to an empty GameObject and press Play.
    /// </summary>
    [RequireComponent(typeof(BackendClient))]
    public class MatchmakingDemo : MonoBehaviour
    {
        public string playerName = "player1";
        public string mode = "casual";
        public string region = "local";

        BackendClient client;
        string status = "Offline";
        readonly List<string> log = new List<string>();
        Vector2 scroll;

        void Awake()
        {
            client = GetComponent<BackendClient>();

            client.OnEvent += (type, payload) =>
            {
                if (type == "pong") return;
                Log($"{type} {Compact(payload)}");
                UpdateStatus(type);
            };
            client.OnMatchFound += match =>
                Log($"Match {match.matchId}: connect to {match.serverAddr} and send your join ticket");
            client.OnError += error => Log("Error: " + error);
            client.OnDisconnected += () => status = "Disconnected";
        }

        void UpdateStatus(string type)
        {
            switch (type)
            {
                case "match.queued": status = "In queue"; break;
                case "match.found": status = "Playing"; break;
                case "match.ended":
                case "match.queue_left": status = "Online"; break;
            }
        }

        async void Run(Func<Task> action)
        {
            try { await action(); }
            catch (Exception e) { Log(e.Message); }
        }

        void OnGUI()
        {
            GUILayout.BeginArea(new Rect(10, 10, 520, Screen.height - 20));
            GUILayout.Label($"Status: {status}");

            if (string.IsNullOrEmpty(client.AccessToken))
            {
                playerName = GUILayout.TextField(playerName);
                if (GUILayout.Button("Log in (dev mode)"))
                    Run(async () =>
                    {
                        await client.LoginMetaQuest("unity_" + playerName);
                        status = "Logged in";
                        Log("Logged in as unity_" + playerName);
                    });
            }
            else if (!client.IsConnected)
            {
                if (GUILayout.Button("Connect"))
                    Run(async () =>
                    {
                        await client.Connect();
                        status = "Online";
                        Log("Connected");
                    });
            }
            else
            {
                if (GUILayout.Button($"Join queue ({mode}, {region})")) Run(() => client.JoinQueue(mode, region));
                if (GUILayout.Button("Leave queue")) Run(() => client.LeaveQueue(mode, region));
                if (GUILayout.Button("Disconnect")) Run(client.Disconnect);
            }

            scroll = GUILayout.BeginScrollView(scroll);
            foreach (var line in log) GUILayout.Label(line);
            GUILayout.EndScrollView();
            GUILayout.EndArea();
        }

        void Log(string line)
        {
            log.Add($"{DateTime.Now:HH:mm:ss}  {line}");
            if (log.Count > 200) log.RemoveAt(0);
            scroll.y = float.MaxValue;
        }

        // Shows a payload on one line, with the join ticket hidden: it works like a password.
        static string Compact(JToken payload)
        {
            if (payload == null || payload.Type == JTokenType.Null) return "";
            if (payload is JObject obj && obj["joinTicket"] != null)
            {
                var copy = (JObject)obj.DeepClone();
                copy["joinTicket"] = "(hidden)";
                return copy.ToString(Formatting.None);
            }
            return payload.ToString(Formatting.None);
        }
    }
}