declare module '/wails/runtime.js' {
  export interface CancellablePromise<T> extends Promise<T> {
    cancel(): void;
  }
  export const Call: {
    ByID<T = unknown>(id: number, ...args: unknown[]): CancellablePromise<T>;
    ByName<T = unknown>(
      name: string,
      ...args: unknown[]
    ): CancellablePromise<T>;
  };
}
