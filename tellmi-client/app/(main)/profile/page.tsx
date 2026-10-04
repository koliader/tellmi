import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Your profile",
  description: "Your avatar, bio, posts and comments.",
};

import { ProfilePage } from "@/src/screens/Profile";

export default function Profile() {
  return <ProfilePage />;
}
