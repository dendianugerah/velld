import type { ComponentProps } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

function visiblePages(current: number, total: number) {
  if (total <= 5) return Array.from({ length: total }, (_, i) => i + 1);
  const pages: (number | "ellipsis")[] = [1];
  if (current > 3) pages.push("ellipsis");
  for (
    let i = Math.max(2, current - 1);
    i <= Math.min(current + 1, total - 1);
    i++
  )
    pages.push(i);
  if (current < total - 2) pages.push("ellipsis");
  pages.push(total);
  return pages;
}

type PageLinkProps = ComponentProps<"a"> & {
  variant?: "outline" | "ghost";
  size?: "default" | "icon";
};

export function CustomPagination({
  currentPage,
  totalPages,
  onPageChange,
}: {
  currentPage: number;
  totalPages: number;
  onPageChange: (page: number) => void;
}) {
  const link = (
    page: number,
    { className, variant = "ghost", size = "default", ...props }: PageLinkProps,
  ) => (
    <a
      href="#"
      className={cn(buttonVariants({ variant, size }), className)}
      onClick={(e) => {
        e.preventDefault();
        if (page >= 1 && page <= totalPages) onPageChange(page);
      }}
      {...props}
    />
  );
  return (
    <nav
      role="navigation"
      aria-label="pagination"
      className="mx-auto flex w-full justify-center"
    >
      <ul className="flex flex-row items-center gap-1">
        <li>
          {link(currentPage - 1, {
            "aria-label": "Go to previous page",
            "aria-disabled": currentPage <= 1,
            tabIndex: currentPage <= 1 ? -1 : undefined,
            className: cn(
              "gap-1 pl-2.5",
              currentPage <= 1 && "pointer-events-none opacity-50",
            ),
            children: (
              <>
                <ChevronLeft className="h-4 w-4" />
                <span>Previous</span>
              </>
            ),
          })}
        </li>
        {visiblePages(currentPage, totalPages).map((page, index) => (
          <li key={`${page}-${index}`}>
            {page === "ellipsis" ? (
              <span className="px-4">...</span>
            ) : (
              link(page, {
                "aria-current": page === currentPage ? "page" : undefined,
                variant: page === currentPage ? "outline" : "ghost",
                size: "icon",
                children: page,
              })
            )}
          </li>
        ))}
        <li>
          {link(currentPage + 1, {
            "aria-label": "Go to next page",
            "aria-disabled": currentPage >= totalPages,
            tabIndex: currentPage >= totalPages ? -1 : undefined,
            className: cn(
              "gap-1 pr-2.5",
              currentPage >= totalPages && "pointer-events-none opacity-50",
            ),
            children: (
              <>
                <span>Next</span>
                <ChevronRight className="h-4 w-4" />
              </>
            ),
          })}
        </li>
      </ul>
    </nav>
  );
}
