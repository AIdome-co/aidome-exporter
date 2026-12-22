# Linux

Download the file for your architecture from the
[releases page](https://github.com/AIdome-co/aidome-exporter/releases).

## deb or rpm, as a systemd service

Needs systemd 247 or newer, for example Debian 11, Ubuntu 22.04 or RHEL 9.

```bash
sudo dpkg -i aidome-exporter_*_linux_amd64.deb   # or: sudo rpm -i ...rpm
sudoedit /etc/aidome-exporter/aidome-exporter.env   # set AIDOME_URL
sudo install -m 0600 /dev/stdin /etc/aidome-exporter/key   # paste the key, then Ctrl-D
sudo systemctl enable --now aidome-exporter
curl -s http://127.0.0.1:9877/metrics | grep aidome_exporter_up
```

The service listens on port 9877 on every interface. To limit it, set
`EXPORTER_ARGS=--web.listen-address=127.0.0.1:9877` in the environment file.
Restart after changing the key or the settings.

## Binary

```bash
tar -xzf aidome-exporter_*_linux_amd64.tar.gz
AIDOME_URL=https://aidome.example.com ./aidome-exporter --aidome.key-file=./aidome_key
```
