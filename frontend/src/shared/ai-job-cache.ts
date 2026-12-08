const activeJobs = new Map<string, unknown>();

export function getCachedAIJob<T>(profile: string): T | undefined {
  return activeJobs.get(profile) as T | undefined;
}

export function setCachedAIJob<T>(profile: string, job: T | undefined) {
  if (!job) {
    activeJobs.delete(profile);
    return;
  }
  activeJobs.set(profile, job);
}

export function clearCachedAIJobs() {
  activeJobs.clear();
}
