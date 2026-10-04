import type { Metadata } from "next";
import { PostViewPage } from "@/src/screens/Post/View";
import { serverApiUrl } from "@/src/share/lib/gatewayOrigin";

export default async function PostPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  return <PostViewPage postId={id} />;
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;

  const post = await fetchPostTitle(id);

  if (!post) {
    return { title: "Post" };
  }

  return {
    title: { absolute: post.title },
    description: post.description.slice(0, 160),
  };
}

async function fetchPostTitle(
  id: string,
): Promise<{ title: string; description: string } | null> {
  try {
    const res = await fetch(serverApiUrl(`/posts/${id}`), {
      cache: "no-store",
    });

    if (!res.ok) {
      return null;
    }

    const post = (await res.json()) as {
      title?: unknown;
      description?: unknown;
    };

    if (typeof post.title !== "string" || post.title.length === 0) {
      return null;
    }

    return {
      title: post.title,
      description: typeof post.description === "string" ? post.description : "",
    };
  } catch {
    return null;
  }
}
