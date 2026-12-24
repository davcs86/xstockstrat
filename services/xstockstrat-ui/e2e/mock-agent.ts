/**
 * Mock of the agent's internal tool catalog (AgentService, mutual TLS) on AGENT_ENDPOINT's port, for
 * /accounts/mcp-tools, which is loaded on the server (feature 391).
 */
import * as http2 from 'node:http2';
import type { JsonObject } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';
import { connectNodeAdapter } from '@connectrpc/connect-node';
import { AgentService } from '@xstockstrat/proto/agent/v1/agent_pb';
import { HEADER_USER_ID } from '../src/lib/headers';
import { SAMPLE_TOOLS } from './fixtures/mcpTools';
import { MCP_TOOLS_UNREACHABLE } from './fixtures/users';
import { tlsOptions } from './mock-backend';

export const AGENT_MOCK_PORT = 9094;

let server: http2.Http2SecureServer | null = null;
const sessions = new Set<http2.Http2Session>();

export async function startMockAgent(): Promise<void> {
  const handler = connectNodeAdapter({
    routes(router) {
      router.service(AgentService, {
        async listTools(_req, ctx) {
          if (ctx.requestHeader.get(HEADER_USER_ID) === MCP_TOOLS_UNREACHABLE.id) {
            throw new ConnectError('agent unavailable', Code.Unavailable);
          }
          return {
            tools: SAMPLE_TOOLS.map((tool) => ({
              ...tool,
              inputSchema: tool.inputSchema as JsonObject,
            })),
          };
        },
      });
    },
  });
  await new Promise<void>((resolve, reject) => {
    server = http2.createSecureServer(tlsOptions(), handler);
    server.on('session', (session) => {
      sessions.add(session);
      session.on('close', () => sessions.delete(session));
    });
    server.on('error', reject);
    server.listen(AGENT_MOCK_PORT, '127.0.0.1', () => resolve());
  });
}

export async function stopMockAgent(): Promise<void> {
  const closing = server;
  server = null;
  if (!closing) return;
  // The BFF keeps its h2 session open; close() alone would wait for it.
  for (const session of sessions) session.destroy();
  await new Promise<void>((resolve) => closing.close(() => resolve()));
}
