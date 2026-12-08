---
option: security.acme.acceptTerms
related: security.acme.defaults.email, security.acme.certs, services.nginx.virtualHosts.<name>.enableACME
rank: 3
---

ACME is how NixOS gets free HTTPS certificates automatically, by default from Let's Encrypt, for example when you set `enableACME` on an nginx site. Setting this to `true` means you accept the certificate provider's terms of service; NixOS refuses to build any configuration that requests certificates until you do. Setting `security.acme.defaults.email` is optional but recommended. Leave it off if you do not run a public website or service. If certificate renewals later fail, websites relying on them stop working over HTTPS when the old certificates expire.

```nix
security.acme.acceptTerms = true;
```
