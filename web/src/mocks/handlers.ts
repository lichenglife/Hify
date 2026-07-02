import type { HttpHandler } from 'msw'
import { authHandlers } from './handlers/auth'
import { usersHandlers } from './handlers/users'
import { providersHandlers } from './handlers/providers'
import { apiKeysHandlers } from './handlers/apiKeys'
import { appsHandlers } from './handlers/apps'
import { conversationsHandlers } from './handlers/conversations'
import { datasetsHandlers } from './handlers/datasets'
import { mcpToolsHandlers } from './handlers/mcpTools'
import { workflowsHandlers } from './handlers/workflows'
import { logsHandlers } from './handlers/logs'
import { systemHandlers } from './handlers/system'
import { filesHandlers } from './handlers/files'

export const handlers: HttpHandler[] = [
  ...authHandlers,
  ...usersHandlers,
  ...providersHandlers,
  ...apiKeysHandlers,
  ...appsHandlers,
  ...conversationsHandlers,
  ...datasetsHandlers,
  ...mcpToolsHandlers,
  ...workflowsHandlers,
  ...logsHandlers,
  ...systemHandlers,
  ...filesHandlers,
]
