# GoHell

A Minecraft Bedrock hack proxy built on [Gophertunnel](https://github.com/Sandertv/gophertunnel), by [frogcreative](https://github.com/frogcreative).

GoHell sits between your game and a server. Your client joins GoHell, GoHell joins the server with your Microsoft account, and every module works by reading or rewriting the packets that pass through.

Use it on servers you own or where you have permission. Most public servers forbid it and ban for it.

## Setup

1. Unzip `gophertunnel-master` next to this folder, so `../gophertunnel-master` exists. The `replace` line in `go.mod` points there.
2. Run `go mod tidy` once (needs internet).
3. Run `go run .`. The first run writes `config.json`. Set `remote_address` to the server and run again.
4. Sign in with the device code printed in the terminal. The token is saved to `token.json`.
5. In Minecraft, add a server with the address of the machine running GoHell and port `19132`. Consoles cannot add servers by hand, use a tool such as BedrockConnect.

## Commands

Type them in chat with a leading slash. They never reach the server.

| Command | What it does |
| --- | --- |
| `/.gohell` | Opens the main menu. |
| `/.list` | Lists modules and their state. |
| `/.<module> on\|off\|toggle` | Switches a module. |
| `/.<module>` or `/.<module> settings` | Opens that module's settings form. |
| `/.<module> set <setting> <value>` | Changes one setting without the form. |
| `/.<module> status` | Shows whether it is on. |

Typing `.killaura on` as plain chat works as well. Settings are saved to `settings.json`. Modules always start off.

## Modules

| Module | Command | Aliases | Notes |
| --- | --- | --- | --- |
| Kill Aura | `/.killaura` | `ka`, `aura` | Range, attacks per second, targets, FOV, face target, swing, target filters. |
| Scaffold | `/.scaffold` | `scaffolding`, `scafold` | Hold a block. Delay and swing. |
| Reach | `/.reach` | | Turns missed swings into attacks up to the set distance. |
| Full Brightness | `/.fullbright` | `fb`, `brightness` | Night vision effect, reapplied on a timer. |
| Fly | `/.fly` | `flight` | Ability mode (creative flight) or motion mode. |
| Jump | `/.jump` | | Jump power and mid-air jumps. |
| Velocity | `/.velocity` | `vel` | Scales server knockback by percent. |
| Anti Knockback | `/.antiknockback` | `antikb`, `akb` | Cancels server knockback per axis, with a chance. |

## Limits

- Everything is judged from packets only. There is no chunk data, so Scaffold guesses the support block from floor collisions and every hitbox is player sized.
- Servers with strict movement or combat checks will flag Fly, Reach, Scaffold and Kill Aura.
- Velocity and Anti Knockback only see knockback sent as motion packets.
- Forms cannot open while the chat screen is closing, so GoHell waits a moment and retries.
