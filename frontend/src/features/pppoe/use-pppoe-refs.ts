import { useRef } from 'react';
import type { PPPoERefs } from './pppoe-state';
function useDetailRefs() {
  const detailTriggerRef = useRef<HTMLElement | null>(null);
  const detailHeadingRef = useRef<HTMLHeadingElement>(null);
  const focusedControlRef = useRef<HTMLElement | null>(null);
  const searchControlRef = useRef<HTMLInputElement>(null);
  return {
    detailTriggerRef,
    detailHeadingRef,
    focusedControlRef,
    searchControlRef,
  };
}
function useExportRefs() {
  const exportControlRef = useRef<HTMLButtonElement>(null);
  const csvExportControlRef = useRef<HTMLButtonElement>(null);
  const exportFocusRef = useRef<'sanitized' | 'operational' | ''>('');
  return {
    exportControlRef,
    csvExportControlRef,
    exportFocusRef,
  };
}
function useReadRefs() {
  const lifeRef = useRef({ generation: 0 });
  const primaryRef = useRef<HTMLButtonElement>(null);
  const workspaceRef = useRef<HTMLElement>(null);
  const detailIntentRef = useRef(0);
  return { lifeRef, primaryRef, workspaceRef, detailIntentRef };
}
export function usePPPoERefs(): PPPoERefs {
  return { ...useDetailRefs(), ...useExportRefs(), ...useReadRefs() };
}
