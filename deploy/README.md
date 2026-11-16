# Deploying the service on a Windows machine

`install_service.ps1` is a **generic template**. Fill in the parameters before
running it as Administrator on the target machine. It contains no credentials.

Critical requirement: the service must run in the **user's visible session**
(`Console Session# 1`). A normal Windows Service, an SSH-launched process, or a
SYSTEM scheduled task all land in `SessionId=0`, where GUI and `SendInput`
cannot reach the interactive desktop. An `-AtLogOn` task with
`-LogonType Interactive` is what makes it work - and it also provides
auto-start.

```powershell
.\install_service.ps1 -ExePath 'C:\Program Files\WindowsMCP\windows-mcp-gfn.exe' `
                      -WindowsUser 'User' -Token '<GENERATE_A_RANDOM_TOKEN>' `
                      -Port 8090 -AllowSubnet '192.168.0.0/24'
```

After the task runs, verify from the control machine:

```powershell
python ..\tools\launch_mcp.py
```

Known Windows Defender pitfall: on first silent launch Defender may create an
**Inbound Block** rule for the exe. Block rules take precedence over Allow rules
and cause connection timeouts. If `/health` is unreachable, delete the automatic
Block rules and add a program-level Allow rule. See `GFN_GUIDE.md` section 1.4.
