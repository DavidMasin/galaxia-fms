// Whether the stop sheet is open. It is kept apart from everything else, so that opening it waits for nothing.

import { createContext, type ReactNode, useContext, useMemo, useState } from 'react';
import { Keyboard } from 'react-native';
import { haptics } from '@/components/haptics';

interface StopSheet { open: boolean; show: () => void; hide: () => void }

const StopContext = createContext<StopSheet>({ open: false, show: () => undefined, hide: () => undefined });

export function StopProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const value = useMemo(() => ({
    open,
    show: () => {
      setOpen(true);
      Keyboard.dismiss();
      haptics.heavy();
    },
    hide: () => setOpen(false),
  }), [open]);
  return <StopContext.Provider value={value}>{children}</StopContext.Provider>;
}

export const useStopSheet = () => useContext(StopContext);
