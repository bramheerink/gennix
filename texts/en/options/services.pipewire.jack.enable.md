---
option: services.pipewire.jack.enable
related: services.pipewire.enable, services.pipewire.pulse.enable, security.rtkit.enable
rank: 6
---

Lets programs made for JACK, the low-latency audio system used in music production (DAWs like Ardour, synthesizers, effects), run on top of PipeWire. You then do not need a separate JACK server, and pro-audio programs can share the sound card with normal apps. Leave it off unless you use such software. It requires `services.pipewire.enable` and must not be combined with the standalone JACK service `services.jack.jackd.enable`.

```nix
services.pipewire.jack.enable = true;
```
