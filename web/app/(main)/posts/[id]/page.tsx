import type { Metadata } from "next";
import { PostViewPage } from "@/src/screens/Post/View";
import { fetchPostMeta } from "@/src/share/api/server";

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

  const post = await fetchPostMeta(id);

  if (!post) {
    return { title: "Post" };
  }

  return {
    title: { absolute: post.title },
    description: post.description.slice(0, 160),
  };
}
