import type { Metadata } from "next";
import { PublicProfilePage } from "@/src/screens/Profile";
import { fetchProfileMeta } from "@/src/share/api/server";

export default function UserProfile() {
  return <PublicProfilePage />;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;

  const profile = await fetchProfileMeta(id);

  return {
    title: profile ? { absolute: `${profile.username} on Tellmi` } : "Profile",
    description: profile?.bio
      ? profile.bio.slice(0, 160)
      : "A Tellmi member's posts.",
  };
}
