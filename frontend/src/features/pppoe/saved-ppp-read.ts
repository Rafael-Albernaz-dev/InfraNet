export function savedReadFailed(failures: number, hasPrevious: boolean) {
  return failures >= 3 || (failures > 0 && !hasPrevious);
}
