# Contributing to Misiv admin

Thank you for helping. Issues and pull requests are welcome on
[GitHub](https://github.com/gsid-nl/misiv-admin). Report a security problem in private, as
[SECURITY.md](SECURITY.md) tells.

## Before you start

For anything larger than a small fix, open an issue first, with what you want to change and why.

Your first pull request also adds your name to [CONTRIBUTORS.md](CONTRIBUTORS.md). That is how you sign
the [Contributor License Agreement](CLA.md), which is needed because Misiv admin has two licenses. You
keep the copyright on your work, and it stays open source. A check on the pull request looks whether
your name is there.

## What fits

- **One program** next to Misiv server, that only talks to its administration API. What the mail
  server does belongs in [Misiv server](https://github.com/gsid-nl/misiv-server).
- **No scripts or fonts from elsewhere** in the page: everything it loads comes with it.
- Dependencies need a good reason.

## Working on it

You need Go 1.26 and Node 24:

```sh
make web        # builds the page into web/dist
go vet ./... && go test -race ./...
```

For the page alone, `cd web && npm run dev` serves it on port 5204 and sends `/api` to a
`misiv-admin` that runs on 127.0.0.1:8094.

- A change comes with a test that fails without it.
- Code is formatted with `gofmt`, and each Go file starts with the two lines about the copyright and
  the license that the others have.
- Comments, messages and documentation are in plain English. They say why, not what the code says
  already.

Keep a pull request to one change, and say in the commit message what changed and why.
