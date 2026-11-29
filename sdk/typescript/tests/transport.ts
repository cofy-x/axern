/**
 * @license
 * Copyright 2026 cofy-x
 * SPDX-License-Identifier: Apache-2.0
 */

import type test from "node:test";
import * as grpc from "@grpc/grpc-js";

import { AxernClient } from "../src/client/index.js";

export async function transportClient(t: test.TestContext, register: (server: grpc.Server) => void): Promise<AxernClient> {
  const server = new grpc.Server();
  register(server);
  t.after(() => server.forceShutdown());
  const port = await new Promise<number>((resolve, reject) => {
    server.bindAsync("127.0.0.1:0", grpc.ServerCredentials.createInsecure(), (error, port) => {
      if (error) reject(error);
      else resolve(port);
    });
  });
  const client = new AxernClient({ endpoint: `127.0.0.1:${port}`, credentials: grpc.credentials.createInsecure(), proxyMode: "direct" });
  t.after(() => client.close());
  return client;
}
