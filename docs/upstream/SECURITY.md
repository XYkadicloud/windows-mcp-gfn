# Security Policy

## Supported Versions

We release security updates for the following versions:

| Version | Supported          |
| ------- | ------------------ |
| 0.1.x   | :white_check_mark: |

## Reporting a Vulnerability

We take security vulnerabilities seriously. If you discover a security issue, please follow these steps:

### 1. Do NOT create a public GitHub issue

Security vulnerabilities should not be disclosed publicly until they have been addressed.

### 2. Report privately

Send an email to: **security@yourdomain.com** (Update this)

Include:
- Description of the vulnerability
- Steps to reproduce
- Potential impact
- Suggested fix (if any)

### 3. Response timeline

- **Initial response**: Within 48 hours
- **Status update**: Within 7 days
- **Fix timeline**: Depends on severity
  - Critical: 1-7 days
  - High: 7-30 days
  - Medium: 30-90 days
  - Low: Next release cycle

### 4. Disclosure policy

- We will work with you to understand and address the issue
- We will credit you in the security advisory (unless you prefer to remain anonymous)
- We will publicly disclose the vulnerability after a fix is released
- We request 90 days before public disclosure to allow users to update

## Security Considerations

### Windows API Usage

This project makes extensive use of Windows APIs. Key security considerations:

1. **Privilege Escalation**: Some operations may require administrator privileges
2. **Input Validation**: All user inputs are validated before passing to Windows APIs
3. **Memory Safety**: Go's memory management helps prevent buffer overflows
4. **DLL Loading**: We use `syscall.NewLazyDLL` to safely load Windows DLLs

### MCP Protocol

1. **Transport Security**: 
   - stdio: Inherits security from parent process
   - SSE: HTTP-based, should be used with localhost or behind reverse proxy with HTTPS

2. **Input Sanitization**: All tool inputs are validated against JSON schemas

3. **Command Execution**: PowerShell tool executes commands with user's privileges
   - Inputs are not escaped/modified
   - Users should be aware of command injection risks
   - Consider sandboxing for untrusted inputs

### Known Security Limitations

1. **No Authentication**: MCP protocol currently has no built-in authentication
   - Use network-level controls (firewall, VPN)
   - Bind to localhost only in SSE mode
   - Use with trusted AI agents only

2. **No Authorization**: All tools have equal access
   - No per-tool permission system
   - Agent has full user privileges
   - Consider running in limited user account

3. **PowerShell Execution**: Direct command execution without sandboxing
   - Same security context as MCP server
   - No command validation/filtering
   - Use with caution

4. **Screenshot Capture**: Can capture sensitive information
   - Includes all visible screen content
   - May capture passwords, personal data
   - AI agent receives full screenshots

5. **UI Automation**: Can interact with any UI element
   - Can click buttons, enter text
   - No safety checks on actions
   - Potential for unintended consequences

## Security Best Practices

### For Users

1. **Run with Least Privilege**: Don't run as administrator unless necessary
2. **Review Actions**: Understand what the AI agent is doing
3. **Trusted Networks**: Use on trusted networks only
4. **Update Regularly**: Keep Windows MCP Go updated
5. **Monitor Activity**: Review logs and actions

### For Developers

1. **Input Validation**: Validate all inputs thoroughly
2. **Error Handling**: Don't expose sensitive information in errors
3. **Code Review**: Review security-sensitive code carefully
4. **Dependencies**: Keep dependencies updated
5. **Testing**: Include security test cases

### For Deployment

1. **Network Isolation**: Use firewall rules to restrict access
2. **HTTPS**: Use HTTPS reverse proxy for SSE mode
3. **Logging**: Enable logging for audit trail
4. **Monitoring**: Monitor for suspicious activity
5. **Updates**: Establish update process

## Secure Configuration

### Minimal Exposure (stdio mode)

```json
{
  "mcpServers": {
    "windows-mcp": {
      "command": "C:\\path\\to\\windows-mcp.exe"
    }
  }
}
```

### Network Mode with Localhost Only

```bash
# Bind to localhost only
windows-mcp.exe -transport sse -host 127.0.0.1 -port 8000
```

### With Reverse Proxy (Production)

```nginx
server {
    listen 443 ssl;
    server_name mcp.yourdomain.com;
    
    ssl_certificate /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;
    
    location / {
        proxy_pass http://127.0.0.1:8000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        
        # Authentication
        auth_basic "Restricted";
        auth_basic_user_file /etc/nginx/.htpasswd;
    }
}
```

## Vulnerability History

No vulnerabilities have been reported yet.

## Security Updates

Security updates will be announced:
1. GitHub Security Advisories
2. Release notes
3. Email notification (if registered)

## Contact

For security-related questions: **security@yourdomain.com**

For general questions: [GitHub Issues](https://github.com/difyz9/windows-mcp-go/issues)

---

Last updated: 2024-01-XX
