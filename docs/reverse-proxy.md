# Reverse proxy

The wheel speaks plain HTTP on two ports. Any reverse proxy works, because the pages use relative links and ordinary HTTP streaming (Server-Sent Events), not WebSockets. The proxy provides HTTPS.

Two rules:

- **Do not buffer `/api/events`**, or spins arrive late. The app already asks Nginx not to.
- **Set `X-Forwarded-For` and `X-Forwarded-Proto`.** They are used for the login limit and for secure cookies, and are accepted only from the addresses under Settings → Trusted proxies.

If the proxy runs on another computer, change the listening addresses to that network, add the proxy's address to the trusted proxies, and allow the ports in Windows Firewall for that address only.

Think twice before publishing the administration port. If you do, restrict it by address or add a second login at the proxy.

The examples publish the wheel at `wheel.example.com`, with administration at `wheel-admin.example.com` for one network only.

## Caddy

```caddyfile
wheel.example.com {
	reverse_proxy 127.0.0.1:8080
}

wheel-admin.example.com {
	@outside not remote_ip 192.168.1.0/24
	abort @outside
	reverse_proxy 127.0.0.1:8081
}
```

## Nginx

```nginx
server {
    listen 443 ssl;
    server_name wheel.example.com;
    ssl_certificate     /path/fullchain.pem;
    ssl_certificate_key /path/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}

server {
    listen 443 ssl;
    server_name wheel-admin.example.com;
    ssl_certificate     /path/fullchain.pem;
    ssl_certificate_key /path/privkey.pem;

    location / {
        allow 192.168.1.0/24;
        deny all;
        proxy_pass http://127.0.0.1:8081;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

## Apache

Needs `mod_proxy`, `mod_proxy_http`, `mod_headers` and `mod_ssl`. Apache adds `X-Forwarded-For` itself.

```apache
<VirtualHost *:443>
    ServerName wheel.example.com
    SSLEngine on
    SSLCertificateFile    /path/fullchain.pem
    SSLCertificateKeyFile /path/privkey.pem
    RequestHeader set X-Forwarded-Proto "https"
    ProxyPass        / http://127.0.0.1:8080/ flushpackets=on
    ProxyPassReverse / http://127.0.0.1:8080/
</VirtualHost>
```

## Traefik

```yaml
http:
  routers:
    wheel:
      rule: Host(`wheel.example.com`)
      service: wheel
      tls: {}
  services:
    wheel:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8080
```

## IIS

Install URL Rewrite and Application Request Routing (ARR). In ARR's server proxy settings, enable the proxy and set **Response buffer threshold** to 0. Allow the `HTTP_X_FORWARDED_PROTO` server variable in URL Rewrite. Then, in the site's `web.config`:

```xml
<configuration>
  <system.webServer>
    <rewrite>
      <rules>
        <rule name="wheel" stopProcessing="true">
          <match url="(.*)" />
          <serverVariables>
            <set name="HTTP_X_FORWARDED_PROTO" value="https" />
          </serverVariables>
          <action type="Rewrite" url="http://127.0.0.1:8080/{R:1}" />
        </rule>
      </rules>
    </rewrite>
  </system.webServer>
</configuration>
```

## Under a path

To serve the wheel at `https://example.com/wheel/`:

- If the proxy removes `/wheel` before forwarding, nothing else is needed.
- If it forwards the full path, set **Public base path** to `/wheel` in the settings.

The final slash matters. When the proxy removes the path itself, make it redirect `/wheel` to `/wheel/`.

The Nginx setup, with and without path removal, is part of how this project was tested. The other examples follow each product's documentation.
