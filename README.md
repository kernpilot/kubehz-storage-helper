# kubehz storage helper

A short-lived process that prepares directories for local Kubernetes persistent
volumes on Space nodes. It runs one operation and exits. It uses no Kubernetes
client, cloud token or network service.

The operator mounts a dedicated storage directory at `/data`. The process
accepts only a lower-case UUID-shaped directory name. It can create a
directory, remove an empty directory, recursively remove the contents of a
released claim, or list a bounded page of directory names. The list goes to
`/dev/termination-log`.

The process runs as root in the helper container. Its mount determines the
data it can change. Never point it at a general-purpose volume or host root.
The provisioner is responsible for binding each claim to the correct node,
authorizing removal and checking volume ownership.

## Development

Run `go test -race ./...` on Linux. Tests use temporary directories.
The container build produces a static binary at `/space-storage`.

## License

[MIT](LICENSE)
