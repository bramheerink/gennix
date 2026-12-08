---
title: Add a website (nginx)
---

A website served by nginx under one host name: a folder with files, or a forward (*reverse proxy*) to a program on this machine, like a photo or media server.

Turn on HTTPS with a free certificate ([enableACME](option:services.nginx.virtualHosts.<name>.enableACME) and [forceSSL](option:services.nginx.virtualHosts.<name>.forceSSL)) when the name is reachable from the internet.
