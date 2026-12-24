# go.vervstack.ru/Velez

Velez is a lightweight working node manager.
It simply serves to starts/stops services on machine using docker.

If you are using verv ecosystem (rscli to build Go applications
and matreshka config to configurate applications) it opens more
robust experience.

Even if you're using only Velez to run containers it is still will
be much better experience than a manual setup (with docker-compose or presumably even a k8s)

# Not tested in production

For now. But with time this part will definitely change

# Download and start

## Russian / GitHub-blocked servers (`verv` CLI)

From any RF datacenter VPS without GitHub access, install `verv` and deploy Velez through the mirrors:

```shell
curl -fsSL https://vervstack.ru/install.sh | sh
sudo /usr/local/bin/verv setup-server --docker-mirror=https://cr-mirror.vervstack.ru
sudo /usr/local/bin/verv deploy-velez --version <velez-image-tag> --mount-daemon-json
```

`setup-server` installs Docker, writes `https://cr-mirror.vervstack.ru` into `/etc/docker/daemon.json` (`registry-mirrors`, preserving other keys), and falls back to `vervstack.ru/mirror` for sysbox packages and SSH keys. `--version` skips the `hub.docker.com` tag-list call.

Full Russian runbook (CR mirror, DMS domains via API, ACME DNS-01 certs via `POST /api/webserver/acme/dns/enable`): [rf-runbook in verv](https://github.com/vervstack/verv/blob/master/docs/rf-runbook.md) or directly without GitHub at `https://vervstack.ru/mirror/rf-runbook.md`.

## Setup scripts

### Shell script

```shell
  wget -qO- scripts.vervstack.ru/init_node.sh | bash
```

### Docker run script

```shell
docker run \
   -p 53890:53890 \
   -d \
   --name velez \
   -v /var/run/docker.sock:/var/run/docker.sock \
   -v /dev/disk:/dev/disk \
   -v /run:/run \
   -v ~/velez:/tmp/velez \
   godverv/velez:latest
}
```

## Parameters

### Default port

You can access running Velez API with `<your-ip>:53890/api` by default

### Access key

Simply a sequence of random ASCII characters.
Must be used to connect to velez and execute API procedures

Key is stored at /tmp/velez/private.key

```shell
curl -X GET --location "http://<your-ip>:53890/api/version" \
    -H "Content-Type: application/json" \
-H "Grpc-Metadata-Velez-Auth: <your_private_key>"
```

It is better to store it in host system (or at least volume)
otherwise every restart private key will be refreshed

### Required volumes

```
-v /var/run/docker.sock:/var/run/docker.sock
-v /dev/disk:/dev/disk
-v /run:/run
```

These volumes are required for proper work of Velez.
You must provide them
# Features checklist

## Basic v1

- [x] Container manager Api
- [ ] Velez admin panel UI
- [ ] Vacuum
- [ ] Configuration synchronization

## Advanced

- [ ] Support Certificates and Basic Auth between nodes and services
- [ ] Human-readable errors parsing
- [ ] Secrets
- [ ] Automatic on-air configuration update

##### generated with love for coding by [RedSock CLI](https://github.com/Red-Sock/rscli)