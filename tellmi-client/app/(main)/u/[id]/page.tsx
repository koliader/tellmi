import type { Metadata } from "next";
import { PublicProfilePage } from "@/src/screens/Profile";
import { serverApiUrl } from "@/src/share/lib/gatewayOrigin";

export default function UserProfile() {
  return <PublicProfilePage />;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;

  const profile = await fetchProfileName(id);

  return {
    title: profile ? { absolute: `${profile.username} on Tellmi` } : "Profile",
    description: profile?.bio
      ? profile.bio.slice(0, 160)
      : "A Tellmi member's posts.",
  };
}

async function fetchProfileName(
  id: string,
): Promise<{ username: string; bio?: string } | null> {
  try {
    const res = await fetch(serverApiUrl(`/profiles/${id}`), {
      cache: "no-store",
    });

    if (!res.ok) {
      return null;
    }

    const profile = (await res.json()) as {
      username?: unknown;
      bio?: unknown;
    };

    if (typeof profile.username !== "string" || profile.username.length === 0) {
      return null;
    }

    return {
      username: profile.username,
      bio: typeof profile.bio === "string" ? profile.bio : undefined,
    };
  } catch {
    return null;
  }
}
