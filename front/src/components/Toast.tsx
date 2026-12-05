export function Toast({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <div className="fixed bottom-20 left-3 right-3 sm:left-auto sm:right-6 md:bottom-6 z-50 sm:max-w-md bg-[#1E293B] text-white px-4 py-3 sm:px-5 sm:py-3.5 rounded-2xl shadow-xl border border-white/10 text-sm sm:text-base font-medium break-words">
      {message}
    </div>
  );
}