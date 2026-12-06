# SSH jump hosts

Velld verifies SSH jump-host keys before sending a password or authenticating with a private key. This applies to connection tests, discovery, backups, and restores. The connection form and API fields have not changed.

1. On the jump host (or through its administrator), obtain the host's **public host key**, for example from `/etc/ssh/ssh_host_ed25519_key.pub`. Verify the key or its fingerprint through a trusted channel. Do not trust an unverified `ssh-keyscan` result.
2. Add the verified key to an OpenSSH `known_hosts` file. Put the exact hostname or address you entered in Velld before the key, for example `jump.example.org ssh-ed25519 <public-key>`. For a non-default port, use `[jump.example.org]:2222 ssh-ed25519 <public-key>`. Velld prefers Ed25519 when the host offers it. For hosts without Ed25519, add their verified ECDSA or RSA public keys.
3. Make the file readable by the Velld API process. Velld uses the API user's `~/.ssh/known_hosts` by default. For Docker, mount the file read-only into the **API** container (for example at `/run/velld/known_hosts`), set `VELLD_SSH_KNOWN_HOSTS=/run/velld/known_hosts` on that container, and recreate it. Then test the connection in Velld.

Existing SSH connections also require enrollment. If a server's key changes, verify the replacement independently before updating the file. Velld will not enroll or replace unknown keys automatically.
