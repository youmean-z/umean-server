import { useRef } from 'react';

type PictureCardProps = {
  label: string;
  src: string;
  accept: string;
  onFile: (file: File) => void;
  onClear: () => void;
};

export function PictureCard({ label, src, accept, onFile, onClear }: PictureCardProps) {
  const inputRef = useRef<HTMLInputElement>(null);

  function openPicker() {
    inputRef.current?.click();
  }

  return (
    <div className="picture-field">
      <span>{label}</span>
      <div className={src ? 'picture-card has-image' : 'picture-card'}>
        {src ? (
          <img src={src} alt="" />
        ) : (
          <button type="button" className="picture-trigger" onClick={openPicker}>
            <span className="picture-plus" aria-hidden="true">
              +
            </span>
            <span>上传</span>
          </button>
        )}
        {src ? (
          <div className="picture-actions">
            <button type="button" onClick={openPicker}>
              更换
            </button>
            <button type="button" onClick={onClear}>
              删除
            </button>
          </div>
        ) : null}
        <input
          ref={inputRef}
          className="picture-input"
          type="file"
          accept={accept}
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = '';
            if (file) onFile(file);
          }}
        />
      </div>
    </div>
  );
}
