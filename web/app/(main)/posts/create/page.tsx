import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "New post",
  description: "Write something and post it.",
};

import { CreatePostPage } from "@/src/screens/Posts/Create";

export default function CreatePost() {
  return (
    <>
      <CreatePostPage />
    </>
  );
}
