import type { Metadata } from "next";
import { AgenticBoardPage } from "@/features/workbench/agentic-board-page";

export const metadata: Metadata = {
  title: {
    absolute: "Agentic Workbench | Multica",
  },
  description:
    "A local no-auth project board where agents are first-class assignees.",
  robots: {
    index: false,
    follow: false,
  },
};

export default function WorkbenchPage() {
  return <AgenticBoardPage />;
}
