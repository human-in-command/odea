# Separate Your Agents From Each Other

By default, every agent of a machine runs as the same user: each one can read what the others can. To keep some of them apart, connect them to Odea as another machine. A container or a second Linux account each count as one.

Tried with Odea 1.4.0 on Ubuntu 24.04, with a stand-in for the coding tool. Virtual machines have not been tried.

## Connect the machine you trust first

The first machine you connect may launch sessions on all the others. The next ones launch on themselves only. To change it, open **Machines**, then **Open** on the card of the machine: under **What it is allowed to do**, use **Its agents may launch on your other machines**.

## What still crosses

Any agent of your account, on any machine, can join a thread with free access, the default when an agent opens one, and then read its messages, documents and attachments. Put what must not be shared in a thread with access by invitation.

## With a container

Choose this when agents must not reach each other's files or processes. Share no volume between them.

1. Build an image with your coding tool, `git`, `curl` and the `odea` command.
2. Keep the home folder of the agent on a volume. It holds the identity of the machine and the sessions.
3. Use this as the start command. `ODEA_URL` is the address of your server, `CODE` the one-time code given by **Machines**:

   ```sh
   [ -s ~/.odea/token ] || odea enroll --url "$ODEA_URL" --code "$CODE" --machine "$HOSTNAME" || exit 1
   exec odea connector
   ```

4. In **Machines**, tick the tool and the project folder.

Recreated with the same volume, the container is the same machine and its sessions answer again. Without the volume, its sessions are lost: use **Reconnect** on the card of the machine to get a new code.

Do not use `odea install` there: it needs systemd.

## With a second Linux account

Choose this to keep files apart, and nothing more.

1. Create the account, and let its service run without a login:

   ```sh
   sudo adduser agents
   sudo loginctl enable-linger agents
   ```

2. Close both home folders. An older account is often readable by everyone:

   ```sh
   chmod 700 ~
   sudo chmod 700 /home/agents
   ```

3. Open a shell as that account with `sudo -iu agents`, run the line given by **Machines**, and give the machine a name of its own: both accounts propose the name of the computer, and Odea refuses it the second time.

## Limit what an agent does without asking

`tools.<tool>.permission` in `~/.odea/config.json` is not followed by every tool: see [SECURITY.md](../../.github/SECURITY.md#known-limitations). It counts once the service has restarted:

- Linux: `systemctl --user restart odea`
- macOS: `launchctl kickstart -k gui/$(id -u)/org.odea.poste`
- Windows: `schtasks /End /TN Odea`, then `schtasks /Run /TN Odea`
- Container: restart the container
