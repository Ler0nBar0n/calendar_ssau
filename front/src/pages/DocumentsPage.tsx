import { format, parseISO } from 'date-fns';
import { ru } from 'date-fns/locale';
import type { CampusEvent } from '../types';
import type { BackendDocument } from '../api';

interface DocumentsPageProps {
  events: CampusEvent[];
  documents: BackendDocument[];
  handleDownloadPdf: (ev: CampusEvent) => void;
  onDownloadDirect: (doc: BackendDocument, format: 'pdf' | 'docx') => void;
}

const KIND_LABELS: Record<BackendDocument['kind'], string> = {
  exemption: 'Справка-освобождение от учебы',
  thanks: 'Благодарственное письмо',
  memo: 'Служебная записка',
};

export function DocumentsPage({ events, documents, onDownloadDirect }: DocumentsPageProps) {
  return (
    <section className="rounded-[25px] border border-[#999999] bg-white p-4 sm:p-8 flex-1 min-w-0" style={{ boxShadow: '0px 0px 10px #999999' }}>
      <h1 className="text-2xl sm:text-3xl font-bold text-black mb-2 break-words">Мои документы и освобождения от учебы</h1>
      <p className="text-gray-600 mb-6">Автоматическая генерация справок-освобождений, служебных записок и благодарственных писем в формате .pdf и .docx</p>

      {documents.length === 0 ? (
        <div className="p-6 rounded-[20px] border border-dashed border-gray-300 text-gray-500">
          Сформированных документов пока нет. Организатор или администратор может выпустить справку в админ-панели после вашей записи на мероприятие.
        </div>
      ) : (
        <div className="flex flex-col gap-4">
          {documents.map((doc) => {
            const ev = events.find((e) => String(e.id) === String(doc.event_id));
            return (
              <div key={doc.id} className="rounded-[20px] border border-[#0A75EA] p-4 sm:p-5 flex flex-col sm:flex-row items-stretch sm:items-center justify-between gap-3 sm:gap-4 bg-blue-50/20">
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-bold text-[#0A75EA]">
                    {KIND_LABELS[doc.kind]} • {format(parseISO(doc.created_at), 'dd.MM.yyyy', { locale: ru })}
                  </div>
                  <div className="text-xl font-bold text-black break-words">
                    {ev ? ev.title : `Документ №${doc.id}`}
                  </div>
                  <div className="text-sm text-gray-600">Шаблон: {doc.kind}.docx → .pdf</div>
                </div>
                <div className="flex gap-2 w-full sm:w-auto shrink-0">
                  <button
                    onClick={() => onDownloadDirect(doc, 'pdf')}
                    className="flex-1 sm:flex-initial px-5 py-2.5 sm:py-3 rounded-[16px] bg-[#0A75EA] text-white font-bold text-center hover:bg-[#0A75EA]/90 transition cursor-pointer"
                  >
                    Скачать .pdf
                  </button>
                  <button
                    onClick={() => onDownloadDirect(doc, 'docx')}
                    className="px-4 py-2.5 sm:py-3 rounded-[16px] border border-[#0A75EA] text-[#0A75EA] font-bold hover:bg-blue-50 transition cursor-pointer"
                  >
                    .docx
                  </button>
                  </div>
                </div>
            );
          })}
        </div>
      )}
    </section>
  );
}