// PM2 production process definition for the MANAX agent stack.
// The publish script performs privileged installation as root before PM2 is invoked.
// PM2 therefore runs only the non-privileged foreground supervisor command.
const path = require('path')

const siteRoot = process.env.MANAX_AGENT_SITE_ROOT || '/home/manax_agent/htdocs/agent.manax.pro'
const binary = process.env.MANAX_AGENT_BINARY || path.join(siteRoot, 'app', 'manax-agent-stack')
const configPath = process.env.MANAX_AGENT_CONFIG || path.join(siteRoot, 'src', 'Manax.AgentStack', 'config', 'manax-agent-stack-private.json')
const passwordFile = process.env.MANAX_WEBUI_PASSWORD_FILE || path.join(siteRoot, 'secrets', 'webui-password')
const apiKeysFile = process.env.MANAX_API_KEYS_FILE || path.join(siteRoot, 'secrets', 'api-keys')
const envFile = process.env.MANAX_ENV_FILE || path.join(siteRoot, '.env')
const directPassword = process.env.MANAX_AGENT_ALLOW_PM2_PASSWORD_ENV === '1' ? (process.env.MANAX_WEBUI_PASSWORD || '') : ''

module.exports = {
  apps: [
    {
      name: process.env.MANAX_AGENT_PM2_NAME || 'manax-agent-stack',
      script: binary,
      args: ['serve', '--config', configPath],
      cwd: path.dirname(binary),
      instances: 1,
      exec_mode: 'fork',
      autorestart: true,
      watch: false,
      max_memory_restart: process.env.MANAX_AGENT_PM2_MAX_MEMORY || '8G',
      kill_timeout: Number(process.env.MANAX_AGENT_PM2_KILL_TIMEOUT_MS || 60000),
      listen_timeout: Number(process.env.MANAX_AGENT_PM2_LISTEN_TIMEOUT_MS || 60000),
      env: {
        MANAX_AGENT_SITE_ROOT: siteRoot,
        MANAX_AGENT_CONFIG: configPath,
        MANAX_WEBUI_PASSWORD: directPassword,
        MANAX_WEBUI_PASSWORD_FILE: passwordFile,
        MANAX_API_KEYS_FILE: apiKeysFile,
        MANAX_ENV_FILE: envFile
      },
      env_production: {
        MANAX_AGENT_SITE_ROOT: siteRoot,
        MANAX_AGENT_CONFIG: configPath,
        MANAX_WEBUI_PASSWORD: directPassword,
        MANAX_WEBUI_PASSWORD_FILE: passwordFile,
        MANAX_API_KEYS_FILE: apiKeysFile,
        MANAX_ENV_FILE: envFile
      }
    }
  ]
}
