// Wails dispatches calls concurrently. Send one revision at a time and collapse
// intermediate edits, so an old response never overwrites the latest draft.
export function draftQueue<T>(write: (draft: T) => PromiseLike<void>) {
  let revision = 0;
  let pending: Promise<void> = Promise.resolve();

  return {
    enqueue(value: T) {
      const current = ++revision;
      pending = pending.catch(() => undefined).then(async () => {
        if (current === revision) await write(value);
      });
      return pending;
    },
    async flush(discard = false) {
      let current;
      do {
        current = pending;
        try {
          await current;
        } catch (error) {
          if (current === pending && !discard) throw error;
        }
      } while (current !== pending);
    },
    reset() {
      revision++;
      pending = Promise.resolve();
    },
  };
}
