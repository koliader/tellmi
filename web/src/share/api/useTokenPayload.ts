"use client";

import { useMemo, useSyncExternalStore } from "react";
import type { IPayload } from "../types/token";
import { tokenStorage } from "./tokenStorage";

// The token lives in a cookie, which the server render cannot see. Rendering
// with "not read yet" on the server and during hydration, then with the cookie,
// keeps the two renders identical -- what reading it in an effect did, without
// the extra state update.
const noSubscription = () => () => {};
const readToken = (): string | null => tokenStorage.getAccessToken() ?? null;
const notReadYet = (): undefined => undefined;

/**
 * The signed-in member's token payload. `isRead` is false until the cookie has
 * been read on the client; until then `payload` is null.
 */
export const useTokenPayload = (): {
  payload: IPayload | null;
  isRead: boolean;
} => {
  const token = useSyncExternalStore(noSubscription, readToken, notReadYet);
  const payload = useMemo(() => {
    if (!token) {
      return null;
    }
    try {
      return tokenStorage.decodeToken(token);
    } catch {
      return null;
    }
  }, [token]);
  return { payload, isRead: token !== undefined };
};
