---
option: security.acme.defaults.email
related: security.acme.acceptTerms
rank: 3
---

The email address used to register an account with the certificate provider (Let's Encrypt by default) when NixOS requests HTTPS certificates. The provider may use it to contact you about problems with your account or certificates. Using one address for all certificates avoids running into account creation limits. It is optional: left empty, NixOS registers without a real address and certificates are still issued. Only matters once you request certificates, which also needs `security.acme.acceptTerms`.

```nix
security.acme.defaults.email = "admin@example.com";
```
