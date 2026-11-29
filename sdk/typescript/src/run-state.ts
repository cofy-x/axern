/**
 * @license
 * Copyright 2026 cofy-x
 * SPDX-License-Identifier: Apache-2.0
 */

export const runStatus = {
  running: 3,
  succeeded: 4,
  failed: 5,
  cancelled: 6,
} as const;

export function isTerminalRunStatus(status: number): boolean {
  return status === runStatus.succeeded || status === runStatus.failed || status === runStatus.cancelled;
}
