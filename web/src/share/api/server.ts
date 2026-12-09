import { serverApiUrl } from "@/src/share/lib/gatewayOrigin";

/*
 * Reads for server components (page metadata). They run on the Next server, so
 * they cannot use the browser `api` instance with its token and refresh
 * handling; only public endpoints belong here. Any failure yields null so a
 * page falls back to a generic title instead of erroring.
 */

const getPublicJson = async (
  path: string,
): Promise<Record<string, unknown> | null> => {
  try {
    const res = await fetch(serverApiUrl(path), { cache: "no-store" });
    if (!res.ok) {
      return null;
    }
    const body: unknown = await res.json();
    return body && typeof body === "object"
      ? (body as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
};

const nonEmpty = (v: unknown): v is string =>
  typeof v === "string" && v.length > 0;

export const fetchPostMeta = async (
  id: string,
): Promise<{ title: string; description: string } | null> => {
  const post = await getPublicJson(`/posts/${id}`);
  if (!post || !nonEmpty(post.title)) {
    return null;
  }
  return {
    title: post.title,
    description: typeof post.description === "string" ? post.description : "",
  };
};

export const fetchProfileMeta = async (
  id: string,
): Promise<{ username: string; bio?: string } | null> => {
  const profile = await getPublicJson(`/profiles/${id}`);
  if (!profile || !nonEmpty(profile.username)) {
    return null;
  }
  return {
    username: profile.username,
    bio: typeof profile.bio === "string" ? profile.bio : undefined,
  };
};
