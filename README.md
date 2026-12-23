# Misiv admin

A web page that shows what a [Misiv server](https://github.com/gsid-nl/misiv-server) does: the mail
that comes in and goes out, what went to Junk or was refused, deliveries and logins, over the last
hour up to 90 days, for all domains or one. It shows the mail programs that accounts log in
with: which program and version, on which system, and how they connect (protocol, encryption, TLS
version, IPv4 or IPv6), also for one account, and the spam that was refused or went to Junk: why
(which blocklist, DMARC, the filter), from which servers and senders, to find mail that should have
come in. Its spam history has each message of the last days as the server judged it: the server,
the sender, From and the subject, SPF, DKIM and DMARC, the score of the own filter and what became of
it for each recipient. A message pasted as it came in can be scanned: what the server would make
of it, with the blocklists, the age of the domain and the scores of the filters, and the filter of
everybody can learn from it that it is spam or not. The settings for spam are there to look at, with
what the filters learned. It also shows the queue: what waits to go out, who sends
most, and what the server could not take in, and it can try a message again or take it out. And
it shows the [LessorMQ](https://lessormq.dev) that the server sends through: what its queues did,
how long messages waited and ran, its workers and its failed messages, which it can try again or
delete, and it can pause a queue.

It runs next to the server, as its own small program, and gets everything from the administration
API of the server and from LessorMQ, with keys of its own. The browser never sees those keys: it
logs in to Misiv admin, which passes on what it asks. Of LessorMQ it passes on only the queues,
their history, workers and messages; not its keys or tenants.

## Installing

On the machine of the server, from the .deb (make deb):

```sh
apt install ./misiv-admin_VERSION_amd64.deb
systemctl enable --now misiv-admin
sudo misiv-admin user:add guido
```

`user:add` gives a link: open it on the device that is to keep the passkey, and the page makes
one, which logs you in. There are no passwords.

The package makes the key for the API itself when misiv-server is on the machine. Otherwise make
one where the server is and put it in `/var/lib/misiv-admin/api-key`:

```sh
misiv-server key:add misiv-admin
```

The package makes the key for LessorMQ too, with the key that Misiv server sends with, and sets
`MISIV_ADMIN_APP_LESSORMQ_URL`. To do that later, give that key (`MISIV_LESSORMQ_KEY` of Misiv
server, or another one of its tenant with the scope admin):

```sh
sudo misiv-admin lessormq:key http://127.0.0.1:8099
```

The page is on `127.0.0.1:8094`, without TLS. From your own computer, through SSH:

```sh
ssh -L 8094:127.0.0.1:8094 mail.example.com
```

and then open http://localhost:8094 (not 127.0.0.1: a passkey is for a name). A web server with TLS
in front of it works too, also in a folder: set `MISIV_ADMIN_APP_URL` to where the page is then,
such as `https://mail.example.com/misiv-admin/`, as the passkeys are for that name and the links
point there. A passkey made through the tunnel does not work there, nor the other way round. The
web server has to send `X-Real-IP`, which Misiv admin uses to slow down wrong logins. With nginx:

```nginx
location = /misiv-admin {
    return 301 https://$host/misiv-admin/;
}
location ^~ /misiv-admin/ {
    proxy_pass http://127.0.0.1:8094/;
    proxy_set_header X-Real-IP $remote_addr;
}
```

## Settings

In `/etc/misiv-admin/misiv-admin.conf`, or in the environment:

| Setting | Default | |
|---|---|---|
| `MISIV_ADMIN_APP_LISTEN` | `127.0.0.1:8094` | where the page is |
| `MISIV_ADMIN_APP_URL` | `http://localhost:PORT/` | where people open it: https, or http on localhost; the passkeys are for its name |
| `MISIV_ADMIN_APP_API` | `http://127.0.0.1:8091` | the administration API of Misiv server |
| `MISIV_ADMIN_APP_KEY_FILE` | `DATA_DIR/api-key` | the file with the key for that API |
| `MISIV_ADMIN_APP_DATA_DIR` | `/var/lib/misiv-admin` | where the people who may log in are kept |
| `MISIV_ADMIN_APP_LESSORMQ_URL` | | LessorMQ; without it the page has no LessorMQ |
| `MISIV_ADMIN_APP_LESSORMQ_KEY_FILE` | `DATA_DIR/lessormq-key` | the file with a key of its tenant, with the scope admin |

## Who may log in

```sh
misiv-admin user:add NAME         add somebody: gives a link to make a passkey
misiv-admin user:passkey NAME     a new link, for another passkey: another device, or a lost one
misiv-admin user:reset NAME       take all passkeys of somebody away, which logs them out; a new link
misiv-admin user:remove NAME      remove somebody
misiv-admin user:list             who may log in, with how many passkeys
```

A link works once, for 24 hours; a new one takes the place of the one before. The file only has a
hash of it. A passkey is one the device finds itself, with a fingerprint, the face or a PIN, so a
login asks for no name. A change counts at once, also in the running program. After 10 wrong
logins or links in a quarter of an hour from one address, that address has to wait. A session
ends after 2 hours without use, and after 24 hours in any case.

Somebody of a version with passwords stays in the list, without a passkey: `user:passkey NAME`
gives the link.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Misiv admin is available under the [GNU Affero General Public License, version 3](LICENSE). A
commercial license is available from GSID for use without the AGPL's obligations, such as building
it into a closed product.

Contributions are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md). Because of the two licenses they
need a [Contributor License Agreement](CLA.md), which you sign in your first pull request. You keep
the copyright on your work, and it stays open source.

Copyright 2026 GSID.
