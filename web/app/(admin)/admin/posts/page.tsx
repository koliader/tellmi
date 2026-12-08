import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Posts · Admin",
  description: "Moderate and remove posts.",
};

export default function AdminPostsPage() {
  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold tracking-tight">Posts</h1>
      <p className="text-sm text-zinc-400">Coming soon — post moderation.</p>
    </div>
  );
}
