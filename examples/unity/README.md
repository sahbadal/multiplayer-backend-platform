# Unity client sample

Two scripts that connect a Unity game to this backend: log in, open the WebSocket, join the queue and react to `match.found` and `match.ended`.

Works in the Editor and in Windows, macOS, Linux, Android and Meta Quest builds. WebGL is not supported (it has no `System.Net.WebSockets`); use a browser WebSocket plugin there, as in the web demo.

## Setup

1. Start the backend: `docker compose --profile app up -d --build` (with `DEV_MODE=true` in `.env`).
2. In Unity (2021.3 LTS or newer): **Window → Package Manager → + → Add package by name** → `com.unity.nuget.newtonsoft-json`.
3. Copy the `Scripts` folder into your project's `Assets`.
4. Create an empty GameObject and add **MatchmakingDemo** (BackendClient is added with it).
5. Press **Play**, then **Log in**, **Connect** and **Join queue**.

A match needs two players. Open http://localhost:8082/demo in a browser and log in, connect and queue one player there; the Unity player and the browser player are matched together.

## Using it in your game

```csharp
var client = GetComponent<BackendClient>();
await client.LoginMetaQuest(questUserId, questNonce); // from the Meta Platform SDK
await client.Connect();

client.OnMatchFound += match =>
{
    // connect to match.serverAddr with your netcode and send match.joinTicket;
    // the game server checks it with the VerifyJoinTicket RPC
};
client.OnMatchEnded += matchId => { /* back to the lobby */ };

await client.JoinQueue("ranked", "asia");
```

`client.OnEvent` gives you every other server event (friends, parties, chat, notifications); see [docs/protocol.md](../../docs/protocol.md) for the full list.

## Testing on a device

A phone or headset cannot reach `localhost` on your PC. Set `identityUrl` and `socialWsUrl` on BackendClient to your PC's LAN IP (for example `http://192.168.1.20:8080` and `ws://192.168.1.20:8082/ws`), and in **Project Settings → Player → Other Settings** set **Allow downloads over HTTP** to *Always allowed* for local testing. Use HTTPS and WSS in production.