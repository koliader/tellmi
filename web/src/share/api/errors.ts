import { AxiosError } from "axios";
import { IQueryError } from "./model/api";

/** The error every request made through `api` fails with. */
export type ApiError = AxiosError<IQueryError>;

/**
 * The gateway's `{ error }` message from a failed request, or undefined when
 * there is none (network failure, empty body, not a request error at all).
 * Callers add their own fallback text.
 */
export const apiErrorMessage = (err: unknown): string | undefined => {
  const message = (err as ApiError | null | undefined)?.response?.data?.error;
  return typeof message === "string" && message.length > 0 ? message : undefined;
};
