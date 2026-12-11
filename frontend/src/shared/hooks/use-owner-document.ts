import { useCallback, useState } from 'react';

export function useOwnerDocument() {
  const [doc, setDoc] = useState<Document>();
  const attach = useCallback((node: HTMLElement | null) => {
    if (node) setDoc(node.ownerDocument);
  }, []);
  return [doc, attach] as const;
}
