import type { Metadata } from "next";
import { EditPostPage } from "@/src/screens/Post/Edit";
import { serverApiUrl } from "@/src/share/lib/gatewayOrigin";

export default async function EditPost({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  return <EditPostPage postId={id} />;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;

  const post = await fetchPostTitle(id);

  if (!post) {
    return { title: "Edit post" };
  }

  return { title: { absolute: `Editing ${post.title}` } };
}

async function fetchPostTitle(id: string): Promise<{ title: string } | null> {
  try {
    const res = await fetch(serverApiUrl(`/posts/${id}`), {
      cache: "no-store",
    });

    if (!res.ok) {
      return null;
    }

    const post = (await res.json()) as { title?: unknown };
    if (typeof post.title !== "string" || post.title.length === 0) {
      return null;
    }

    return { title: post.title };
  } catch {
    return null;
  }
}
