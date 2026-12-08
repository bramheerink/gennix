---
option: services.ollama.enable
related: services.ollama.loadModels, services.ollama.package, services.ollama.host, services.ollama.openFirewall
rank: 5
---

Runs Ollama, a server for running large language models (AI chat models) locally on your own computer, without sending data to the cloud. It listens on `127.0.0.1:11434`, so only this machine can use it by default. Models are downloaded with `ollama pull` or listed in `services.ollama.loadModels`. Models can be several gigabytes each and need a lot of RAM; a supported graphics card speeds things up a lot, which you choose with `services.ollama.package`.

```nix
services.ollama.enable = true;
```
