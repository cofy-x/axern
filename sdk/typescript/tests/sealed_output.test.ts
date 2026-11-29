/**
 * @license
 * Copyright 2026 cofy-x
 * SPDX-License-Identifier: Apache-2.0
 */

import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { PassThrough } from "node:stream";
import test from "node:test";
import * as grpc from "@grpc/grpc-js";

import { serviceConstructor } from "../src/generated/proto.js";
import { transportClient } from "./transport.js";

test("download resolves one Allocation for both manifest and bytes", async (t) => {
  const data = Buffer.from("result");
  const requestedAllocations: string[] = [];
  let runLookups = 0;
  const client = await transportClient(t, (server) => {
    server.addService(serviceConstructor(["axern", "control", "run", "v1", "RunControl"]).service, {
      GetRun(_call: unknown, callback: grpc.sendUnaryData<unknown>) {
        runLookups++;
        callback(null, { run: { allocation_id: "alloc-a" } });
      },
    });
    server.addService(serviceConstructor(["axern", "node", "sandbox", "v1", "NodeSandbox"]).service, {
      GetSealedOutputManifest(call: grpc.ServerUnaryCall<{ allocation_id: string }, unknown>, callback: grpc.sendUnaryData<unknown>) {
        requestedAllocations.push(call.request.allocation_id);
        callback(null, { outputs: [{ output_id: "out-a", status: 1, size_bytes: data.length, sha256: createHash("sha256").update(data).digest("hex") }] });
      },
      DownloadSealedOutput(call: grpc.ServerWritableStream<{ allocation_id: string }, unknown>) {
        requestedAllocations.push(call.request.allocation_id);
        call.write({ data, next_offset: data.length, eof: true });
        call.end();
      },
    });
  });

  const sink = new PassThrough();
  await client.downloadSealedOutput("run-a", "out-a", sink);
  assert.deepEqual(sink.read(), data);
  assert.deepEqual(requestedAllocations, ["alloc-a", "alloc-a"]);
  assert.equal(runLookups, 1);
});
