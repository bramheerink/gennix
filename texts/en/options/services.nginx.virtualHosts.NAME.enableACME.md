---
option: services.nginx.virtualHosts.<name>.enableACME
related: security.acme.acceptTerms, security.acme.defaults.email, services.nginx.virtualHosts.<name>.forceSSL, services.nginx.recommendedTlsSettings
rank: 5
---

Automatically gets a free HTTPS certificate for this site from Let's Encrypt and renews it before it expires. For this to work, the domain name must point to this machine, port 80 must be reachable from the internet, and you must accept the Let's Encrypt terms with `security.acme.acceptTerms`. Setting a contact address in `security.acme.defaults.email` is optional but recommended. Usually combined with `forceSSL` so visitors are redirected to HTTPS. Left off, the site has no certificate unless you provide one.

```nix
services.nginx.virtualHosts."example.com".enableACME = true;
```
