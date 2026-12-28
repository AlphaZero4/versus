import { Link, Route, Routes } from "react-router-dom";
import Layout from "./components/Layout";
import Home from "./pages/Home";
import MarketDetail from "./pages/MarketDetail";
import Search from "./pages/Search";
import Explore from "./pages/Explore";
import Trends from "./pages/Trends";
import Signals from "./pages/Signals";
import Sources from "./pages/Sources";
import Portfolio from "./pages/Portfolio";
import { PUBLIC_SITE } from "./lib/site";

function NotFound() {
  return (
    <div className="card mx-auto max-w-md p-8 text-center">
      <h1 className="text-xl font-semibold">Page not found</h1>
      <Link to="/" className="mt-3 inline-block text-accent hover:underline">
        Back to markets
      </Link>
    </div>
  );
}

export default function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Home />} />
        <Route path="market/:id" element={<MarketDetail />} />
        <Route path="search" element={<Search />} />
        {!PUBLIC_SITE && <Route path="explore" element={<Explore />} />}
        <Route path="trends" element={<Trends />} />
        <Route path="signals" element={<Signals />} />
        {!PUBLIC_SITE && <Route path="sources" element={<Sources />} />}
        <Route path="portfolio" element={<Portfolio />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  );
}
