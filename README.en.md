# Pulse

<p align="center"><a href="README.md">فارسی</a> · <strong>English</strong></p>

[Install](#install) · [Get started](#start) · [Updates and backups](#maintenance) · [Downloads](https://github.com/AmiwrM/Pulse/releases/latest)

Pulse runs on your own server and shows the status of websites, servers, DNS, TLS certificates and proxy configurations in one dashboard. Get outage and recovery alerts through Telegram, browser push or a webhook. The interface is available in English and Persian.

![Pulse dashboard with six sample monitors](docs/dashboard.webp)

<a name="install"></a>

## Install

### On a VPS

On Ubuntu 20.04, 22.04 or 24.04, or Debian 11 or 12, with `sudo` access:

```bash
curl -fsSL https://github.com/AmiwrM/Pulse/releases/latest/download/install.sh -o /tmp/pulse-install.sh
sudo bash /tmp/pulse-install.sh
```

The installer prints the panel address when it finishes. It can configure HTTPS for your domain with Caddy. If you already have a reverse proxy, download the script and run the command below instead. Pulse listens on `127.0.0.1:8080`, and the installer leaves Caddy, port 443 and your firewall alone. Point your reverse proxy to that local address.

```bash
sudo bash /tmp/pulse-install.sh --behind-proxy https://status.example.com --port 8080 --yes
```

If the installer created the admin account, find the sign-in details in `/root/pulse-admin-credentials.txt`. With `--no-admin`, read the code from `/var/lib/pulse/pulse.db.setup-token` and create the admin account in the panel.

### With Docker

[Download and unzip the project files](https://github.com/AmiwrM/Pulse/archive/refs/heads/main.zip). With Docker Compose installed, run these commands from that folder:

```bash
docker compose up -d --build --wait
docker compose exec pulse cat /data/pulse.db.setup-token
```

Open the panel on port `8080` and use the setup code to create the admin account on first run. Data stays in the `pulse-data` volume. Use HTTPS if you expose the panel to the internet.

<a name="start"></a>

## Get started

1. In the dashboard, select **New monitor** and choose what to check. For a website, start with HTTP.
2. In **Notifications**, connect a channel and send a test message. On iPhone, browser push works after you add the panel to your Home Screen.
3. To see CPU, memory and disk usage on a VPS, go to **Servers → Add server**, then run the agent install command on that VPS.

For automatic DNS failover, connect Cloudflare in the panel and set a backup address for an `A` or `AAAA` record. Full proxy checks require Xray, which the standard VPS and Docker installs provide.

<a name="maintenance"></a>

## Status pages

Create a draft under **Status pages**. Choose a monitor or an individual proxy configuration and give it a public name. Select a destination agent for a direct connection and add an intermediate agent for a tunnel. Traffic reflects the whole node. Pulse measures latency from the check location.

Under **Live bandwidth**, select the agents to include in the total and choose whether to show rates beside destinations. The numbers represent all network traffic reported by the selected agents.

Under **Page visibility**, you can hide service latency for the whole page while keeping each service's own setting, and turn off traffic labels and meters separately for Light, Normal, and Busy.

Choose history rows and periods separately. Gray blocks indicate missing data. Public monitor history starts with the first check after upgrading or changing the source. Reselect changed sources to approve them again.

Preview the draft before publishing. Anyone with the `/status/your-page` link can view it without signing in. Use **Unpublish** to disable the link.

## Updates and backups

- **VPS:** Run `sudo pulse update` for the panel and `sudo pulse-a update` on the agent's server. For logs, use `sudo pulse logs` or `sudo pulse-a logs`.
- **Docker:** Get the latest project files and rerun `docker compose up -d --build`. For logs, use `docker compose logs -f pulse`.
- **Full backup:** Stop the service and back up `/var/lib/pulse` and `/etc/pulse`. For Docker, back up the `pulse-data` volume and your `.env` file if you use one. The panel's JSON export omits some history and private settings; use the full backup to restore an installation.

Upgrading from before `1.11.0` may require signing in again. [Install files and release notes](https://github.com/AmiwrM/Pulse/releases/latest) are available on GitHub. Report problems in [Issues](https://github.com/AmiwrM/Pulse/issues).

Interface font: [Vazirmatn](https://github.com/rastikerdar/vazirmatn), under the [SIL Open Font License](web/fonts/OFL.txt).
