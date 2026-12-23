import HomeView from "@/views/HomeView";
import { getDefaultRun } from "@/lib/data";

export default function Page() {
  return <HomeView bundle={getDefaultRun()} />;
}
