import type { Metadata } from "next";
import { EditPostPage } from "@/src/screens/Post/Edit";
import { fetchPostMeta } from "@/src/share/api/server";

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

  const post = await fetchPostMeta(id);

  if (!post) {
    return { title: "Edit post" };
  }

  return { title: { absolute: `Editing ${post.title}` } };
}
