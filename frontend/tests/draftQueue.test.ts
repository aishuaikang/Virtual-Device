import { expect, test } from "bun:test";
import { draftQueue } from "../src/hooks/draftQueue";

function gate() {
  let release!: () => void;
  const promise = new Promise<void>((resolve) => { release = resolve; });
  return { promise, release };
}

test("rapid changes collapse to the latest revision without concurrent writes", async () => {
  const started = gate(), first = gate();
  const writes: number[] = [];
  const queue = draftQueue<number>(async (draft) => {
    writes.push(draft);
    if (draft === 1) {
      started.release();
      await first.promise;
    }
  });
  void queue.enqueue(1);
  await started.promise;
  const flushing = queue.flush();
  void queue.enqueue(2);
  void queue.enqueue(3);
  await Promise.resolve();
  expect(writes).toEqual([1]);
  first.release();
  await flushing;
  expect(writes).toEqual([1, 3]);
});

test("flush waits for edits added to a still-pending write even when it fails", async () => {
  const started = gate(), first = gate(), last = gate();
  const completed: string[] = [];
  const queue = draftQueue<string>(async (value) => {
    if (value === "old") {
      started.release();
      await first.promise;
      throw new Error("obsolete draft");
    }
    await last.promise;
    completed.push(value);
  });
  const rejected = queue.enqueue("old").catch((error: Error) => error.message);
  await started.promise;
  const flushing = queue.flush();
  void queue.enqueue("latest");
  first.release();
  expect(await rejected).toBe("obsolete draft");
  expect(completed).toHaveLength(0);
  last.release();
  await flushing;
  expect(completed).toEqual(["latest"]);
});

test("failed drafts can be discarded or retried without poisoning later writes", async () => {
  let attempts = 0;
  const queue = draftQueue<string>(async (value) => {
    attempts++;
    if (attempts === 1) throw new Error("temporarily unavailable");
    expect(value).toBe("saved");
  });
  await expect(queue.enqueue("saved")).rejects.toThrow("temporarily unavailable");
  await expect(queue.flush()).rejects.toThrow("temporarily unavailable");
  await queue.flush(true);
  await queue.enqueue("saved");
  await queue.flush();
  expect(attempts).toBe(2);
});

test("reset skips queued drafts belonging to the previous scene", async () => {
  const written: string[] = [];
  const queue = draftQueue<string>(async (value) => { written.push(value); });
  const old = queue.enqueue("old");
  queue.reset();
  await queue.enqueue("new");
  await old;
  await queue.flush();
  expect(written).toEqual(["new"]);
});
