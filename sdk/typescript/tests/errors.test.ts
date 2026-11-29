/**
 * @license
 * Copyright 2026 cofy-x
 * SPDX-License-Identifier: Apache-2.0
 */

import assert from "node:assert/strict";
import test from "node:test";
import * as grpc from "@grpc/grpc-js";
import { serviceConstructor } from "../src/generated/proto.js";
import { transportClient } from "./transport.js";

import {
  AxernRpcError,
  isNotFound,
  isCancelled,
  isUnavailable,
  errorRetryable,
  isPermissionDenied,
  isTimeout,
  rpcCode,
  SandboxTimeoutError,
  SandboxValidationError,
} from "../src/errors/index.js";

test("rpc helpers inspect direct and wrapped grpc codes", () => {
  const notFound = new AxernRpcError("read", { code: 5, details: "missing" });
  const denied = new AxernRpcError("exec", { code: "16", details: "auth" });
  const deadline = new AxernRpcError("exec", { code: 4, details: "timeout" });

  assert.equal(rpcCode(notFound), 5);
  assert.equal(isNotFound(notFound), true);
  assert.equal(isPermissionDenied(denied), true);
  assert.equal(isTimeout(deadline), true);
  assert.equal(isTimeout(new SandboxTimeoutError("ready timeout")), true);
  assert.equal(isCancelled(new AxernRpcError("exec", { code: 1 })), true);
  assert.equal(isUnavailable(new AxernRpcError("exec", { code: 14 })), true);
  assert.equal(errorRetryable(deadline), true);
  assert.equal(errorRetryable(notFound), false);
});

test("Run output errors identify the RPC and its resolved Allocation", async (t) => {
  const client = await transportClient(t, (server) => {
    server.addService(serviceConstructor(["axern", "control", "run", "v1", "RunControl"]).service, {
      GetRun(call: grpc.ServerUnaryCall<{ run_id: string }, unknown>, callback: grpc.sendUnaryData<unknown>) {
        if (call.request.run_id === "run-bound") callback(null, { run: { allocation_id: "alloc-output" } });
        else callback({ code: grpc.status.NOT_FOUND, details: "run missing" });
      },
    });
  });
  await assert.rejects(client.readRunOutput("").next(), SandboxValidationError);
  for (const [runId, operation, allocationId, code] of [
    ["run-missing", "get run", undefined, grpc.status.NOT_FOUND],
    ["run-bound", "read run output", "alloc-output", grpc.status.UNIMPLEMENTED],
  ] as const) {
    await assert.rejects(client.readRunOutput(runId).next(), (error) => {
      assert.ok(error instanceof AxernRpcError);
      assert.equal(error.operation, operation);
      assert.equal(error.allocationId, allocationId);
      assert.equal(rpcCode(error), code);
      return true;
    });
  }
});
