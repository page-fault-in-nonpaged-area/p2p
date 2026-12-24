# p2p

p2p answers one question for an app, close to the app: can this caller pass this lock? It is a permission system like OPA, and its policies are written in Starlark.

**This repository has no product code.** It holds the specification, and the programs that prove p2p from outside. The code is in two other repositories, which lie beside this one:

| Repository | What it is |
|---|---|
| `p2p` | This one: what p2p does, its contracts, the plan, the tasks, and the proof |
| `p2p-d` | The node that decides, the command `p2p` for teams, and `pkg/guard`, the small Go package that protects a block of code |
| `p2p-m` | The management service, where teams create apps, locks, policies, and data. It keeps them in a Postgres database |

## Where to start

The texts are in [specs/001-p2p-authorization](specs/001-p2p-authorization/), and the proof is in [proof](proof/).

| You want to | Read |
|---|---|
| Know what p2p does | [spec.md](specs/001-p2p-authorization/spec.md) |
| See the two APIs | [p2p-d.openapi.yml](specs/001-p2p-authorization/contracts/p2p-d.openapi.yml) and [p2p-m.openapi.yml](specs/001-p2p-authorization/contracts/p2p-m.openapi.yml). `python3 specs/001-p2p-authorization/contracts/serve_swagger.py` shows them in a browser |
| Try it | [quickstart.md](specs/001-p2p-authorization/quickstart.md) |
| Know why it is like this | [decisions.md](specs/001-p2p-authorization/decisions.md) |
| See what the tests showed, for each success criterion | [proof/RESULTS.md](proof/RESULTS.md) |
| See what is finished, and what is open | [tasks.md](specs/001-p2p-authorization/tasks.md) |
| Run the proof yourself, also against a real storage | [proof/README.md](proof/README.md) |
| Find a part of the code | [code-map.md](specs/001-p2p-authorization/contracts/code-map.md) |
| Go on with the work | [workflow.md](specs/001-p2p-authorization/workflow.md) |

## Licence

MIT, see [LICENSE](LICENSE). The files of GitHub Spec Kit in `.specify` and `.claude/skills/speckit-*` are also under MIT, with their own [LICENSE](.specify/LICENSE).
